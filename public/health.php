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
try {
    $cfg=hub_config();
    $schema=row(hub_db($cfg),'SELECT schema_version FROM hub_meta WHERE id=1');
    $ready=(int)($schema['schema_version'] ?? 0)===HUB_VERSION && !($cfg['recovery_hold'] ?? false);
} catch (Throwable) {}
if (!$ready) { http_response_code(503); }
echo js(['service'=>'digital-familiar-travel-hub','protocol'=>HUB_VERSION,'travel_ready'=>$ready]);
