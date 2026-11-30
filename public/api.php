<?php
declare(strict_types=1);
require_once dirname(__DIR__) . '/app/hub.php';
app_headers();
header('Content-Type: application/json; charset=UTF-8');

try {
    if (($_SERVER['REQUEST_METHOD'] ?? '')!=='POST') {
        header('Allow: POST');
        reject(405,'post-required');
    }
    $cfg=hub_config();
    $db=hub_db($cfg);
    rate($db,$cfg,'ip:' . ($_SERVER['REMOTE_ADDR'] ?? ''),360);
    $auth=(string)($_SERVER['HTTP_AUTHORIZATION'] ?? $_SERVER['REDIRECT_HTTP_AUTHORIZATION'] ?? '');
    if (!preg_match('/\ABearer ([0-9a-f]{64})\z/D',$auth,$m)) { reject(401,'authentication-required'); }
    rate($db,$cfg,'api:' . $m[1],100);
    if (strtolower(explode(';',(string)($_SERVER['CONTENT_TYPE'] ?? ''),2)[0])!=='application/json') {
        reject(415,'json-required');
    }
    $body=file_get_contents('php://input',false,null,0,HUB_BODY_MAX+1);
    if ($body===false || strlen($body)>HUB_BODY_MAX) { reject(413,'request-too-large'); }
    try { $a=json_decode($body,true,16,JSON_THROW_ON_ERROR); }
    catch (JsonException) { reject(400,'invalid-json'); }
    if (!is_array($a) || ($a['v'] ?? 0)!==HUB_VERSION) { reject(400,'protocol-mismatch'); }
    echo js(['v'=>HUB_VERSION,'data'=>(new Hub($db,$cfg))->api($a,$m[1])]);
} catch (HubFailure $e) {
    http_response_code($e->status);
    echo js(['v'=>HUB_VERSION,'error'=>$e->getMessage()]);
} catch (Throwable) {
    http_response_code(503);
    echo js(['v'=>HUB_VERSION,'error'=>'hub-unavailable']);
}
