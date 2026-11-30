<?php
declare(strict_types=1);
header('Content-Type: application/json; charset=UTF-8');
header('Cache-Control: no-store');
header('X-Content-Type-Options: nosniff');
if (!in_array($_SERVER['REQUEST_METHOD'] ?? '', ['GET','HEAD'], true)) {
    http_response_code(405);
    header('Allow: GET, HEAD');
    exit;
}
echo json_encode(['service'=>'digital-familiar-travel-hub','stage'=>'scaffold','php'=>'ok','travel_ready'=>false,'database_checked'=>false], JSON_UNESCAPED_SLASHES);
