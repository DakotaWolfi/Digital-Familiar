<?php
declare(strict_types=1);
require_once dirname(__DIR__) . '/app/bootstrap.php';
app_headers();
header('Content-Type: application/json; charset=UTF-8');
if (!in_array($_SERVER['REQUEST_METHOD'] ?? '', ['GET','HEAD'], true)) {
    http_response_code(405);
    header('Allow: GET, HEAD');
    exit;
}
$ready=false;
$experiences=false;
try {
    $cfg=hub_config();
    $db=hub_db($cfg);
    $schema=row($db,'SELECT schema_version FROM hub_meta WHERE id=1');
    $ready=(int)($schema['schema_version'] ?? 0)===HUB_VERSION && !($cfg['recovery_hold'] ?? false);
    if ($ready) {
        query($db,'SELECT 1 FROM visitor_receipts LIMIT 0');
        query($db,'SELECT 1 FROM host_admission LIMIT 0');
        $experiences=true;
    }
} catch (Throwable) {}
if (!$ready) { http_response_code(503); }
echo js(['service'=>'digital-familiar-travel-hub','protocol'=>HUB_VERSION,'travel_ready'=>$ready,'visitor_experiences'=>$experiences]);
