<?php
declare(strict_types=1);

const HUB_VERSION = 1;
const HUB_BODY_MAX = 1900000;

final class HubFailure extends RuntimeException
{
    public function __construct(public readonly int $status, string $reason) { parent::__construct($reason); }
}

function reject(int $status, string $reason): never { throw new HubFailure($status, $reason); }

function hub_config(): array
{
    $name = getenv('DF_TRAVEL_CONFIG') ?: dirname(__DIR__, 2) . '/df-travel-config.php';
    $path = realpath($name);
    if ($path === false || !is_file($path) || !is_readable($path) ||
        str_starts_with($path, dirname(__DIR__) . DIRECTORY_SEPARATOR)) {
        reject(503, 'setup-required');
    }
    $cfg = require $path;
    if (!is_array($cfg)) { reject(503, 'setup-required'); }
    $local = ($cfg['local_test'] ?? false) === true && PHP_SAPI === 'cli-server'
        && in_array($_SERVER['REMOTE_ADDR'] ?? '', ['127.0.0.1','::1'], true);
    $url = parse_url((string)($cfg['base_url'] ?? ''));
    if (!$url || isset($url['user']) || isset($url['pass']) || isset($url['query']) || isset($url['fragment']) ||
        !isset($url['host']) || (!($url['scheme'] === 'https') &&
            !($local && $url['scheme'] === 'http' && $url['host'] === '127.0.0.1'))) {
        reject(503, 'setup-required');
    }
    foreach (['db_host','db_name','db_user','db_password','encryption_key','admin_bootstrap_secret'] as $field) {
        if (!is_string($cfg[$field] ?? null) || $cfg[$field] === '' || str_contains($cfg[$field], 'REPLACE_ME')) {
            reject(503, 'setup-required');
        }
    }
    foreach (['encryption_key','admin_bootstrap_secret'] as $field) {
        if (!preg_match('/\A[0-9a-f]{64}\z/D', $cfg[$field]) || count(array_unique(str_split($cfg[$field]))) < 8) {
            reject(503, 'setup-required');
        }
    }
    if (!$local && ($cfg['local_test'] ?? false)) { reject(503, 'setup-required'); }
    if (!$local && !in_array(strtolower((string)($_SERVER['HTTPS'] ?? '')), ['on','1'], true)) {
        reject(400, 'https-required');
    }
    if ($cfg['encryption_key'] === $cfg['admin_bootstrap_secret'] || !extension_loaded('pdo_mysql') ||
        !extension_loaded('sodium') || !preg_match('/\A[a-zA-Z0-9_-]+\z/D', $cfg['db_name'])) {
        reject(503, 'setup-required');
    }
    $holdPath=$path.'.hold';
    clearstatcache(true,$holdPath);
    $cfg['recovery_hold']=($cfg['recovery_hold'] ?? false) === true || file_exists($holdPath);
    $cfg['local'] = $local;
    return $cfg;
}

function hub_db(array $cfg): PDO
{
    $host = (string)$cfg['db_host'];
    $port = (int)($cfg['db_port'] ?? 3306);
    if (!preg_match('/\A[a-zA-Z0-9.:-]+\z/D', $host) || $port < 1 || $port > 65535) {
        reject(503, 'setup-required');
    }
    $dsn = "mysql:host={$host};port={$port};dbname={$cfg['db_name']};charset=utf8mb4";
    $db = new PDO($dsn, $cfg['db_user'], $cfg['db_password'], [
        PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION, PDO::ATTR_EMULATE_PREPARES=>false,
        PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC, PDO::ATTR_TIMEOUT=>3,
    ]);
    return $db;
}

function token_hash(string $value, array $cfg): string
{
    return hash_hmac('sha256', "df-travel-token-v1\0" . $value, hex2bin($cfg['encryption_key']));
}

function app_headers(): void
{
    header('Cache-Control: no-store');
    header('X-Content-Type-Options: nosniff');
    header('Referrer-Policy: no-referrer');
    header("Content-Security-Policy: default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'");
    header('X-Frame-Options: DENY');
}

function js(array $data): string { return json_encode($data, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE); }
function row(PDO $db,string $sql,array $args=[]): ?array { $s = query($db,$sql,$args); $r=$s->fetch(); return $r === false ? null : $r; }
function query(PDO $db,string $sql,array $args=[]): PDOStatement { $s=$db->prepare($sql); $s->execute($args); return $s; }
function rows(PDO $db,string $sql,array $args=[]): array { return query($db,$sql,$args)->fetchAll(); }
function ident(mixed $value, int $length): string {
    if (!is_string($value) || strlen($value) !== $length || !ctype_xdigit($value) || strtolower($value) !== $value) {
        reject(400, 'invalid-identifier');
    }
    return $value;
}
function label(mixed $value): string {
    if (!is_string($value) || $value === '' || strlen($value) > 96 || preg_match('/[\x00-\x1f\x7f]/', $value)) {
        reject(400, 'invalid-label');
    }
    return $value;
}
function integer(mixed $value, int $min, int $max): int {
    if (!is_int($value) || $value < $min || $value > $max) { reject(400, 'invalid-number'); }
    return $value;
}

function rate(PDO $db, array $cfg, string $who, int $limit): void
{
    $id = token_hash('rate:' . $who, $cfg);
    $r = row($db,'SELECT FLOOR(UNIX_TIMESTAMP()/60) AS bucket');
    $bucket = (int)$r['bucket'];
    query($db,'INSERT INTO rate_windows(id,bucket,attempts) VALUES (?,?,1)
        ON DUPLICATE KEY UPDATE attempts=IF(bucket=VALUES(bucket),attempts+1,1),bucket=VALUES(bucket)',[$id,$bucket]);
    $v = row($db,'SELECT attempts FROM rate_windows WHERE id=?',[$id]);
    if ((int)$v['attempts'] > $limit) { header('Retry-After: ' . max(1, ($bucket + 1) * 60 - time())); reject(429, 'rate-limit'); }
}
