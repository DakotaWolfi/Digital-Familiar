<?php
declare(strict_types=1);
require_once dirname(__DIR__) . '/app/hub.php';
app_headers();
header('Content-Type: text/html; charset=UTF-8');
$path=parse_url($_SERVER['REQUEST_URI'] ?? '/',PHP_URL_PATH);
if (!in_array($path,['/','/index.php'],true)) { http_response_code(404); exit; }
function e(mixed $v): string { return htmlspecialchars((string)$v,ENT_QUOTES|ENT_SUBSTITUTE,'UTF-8'); }
function date_utc(mixed $v): string { return (int)$v ? gmdate('Y-m-d H:i:s',(int)$v).' UTC' : '—'; }
function hidden(string $action): void {
    echo '<input type="hidden" name="csrf" value="'.e($_SESSION['csrf']).'"><input type="hidden" name="action" value="'.e($action).'">';
}
$ready=false; $error=''; $view=[]; $session=[];
try {
    $cfg=hub_config();
    $db=hub_db($cfg);
    $hub=new Hub($db,$cfg);
    $ready=true;
    ini_set('session.use_strict_mode','1');
    ini_set('session.use_only_cookies','1');
    session_set_cookie_params(['secure'=>!$cfg['local'],'httponly'=>true,'samesite'=>'Strict','path'=>'/']);
    session_name('DFTravel');
    if (!session_start()) { reject(503,'Session storage unavailable.'); }
    if (time()-(int)($_SESSION['seen'] ?? 0)>1800) { unset($_SESSION['role'],$_SESSION['id']); }
    $_SESSION['csrf'] ??= bin2hex(random_bytes(32));
    if (($_SERVER['REQUEST_METHOD'] ?? '')==='POST') {
        if (!is_string($_POST['csrf'] ?? null) || !hash_equals($_SESSION['csrf'],$_POST['csrf'])) {
            reject(403,'The session changed. Please reload and retry.');
        }
        $action=$_POST['action'] ?? '';
        if ($action==='login' || $action==='register') {
            rate($db,$cfg,'web:' . ($_SERVER['REMOTE_ADDR'] ?? ''),12);
            $token=$_POST['key'] ?? '';
            if ($action==='register') {
                $token=bin2hex(random_bytes(32));
                $hub->api(['op'=>'register','code'=>$_POST['code'] ?? null,'label'=>$_POST['label'] ?? null],$token);
                $_SESSION['new_owner_key']=$token;
            }
            $identity=is_string($token) ? $hub->login($token) : null;
            if (!$identity) { reject(401,'Invalid household or administrator key.'); }
            session_regenerate_id(true);
            $_SESSION['role']=$identity['role']; $_SESSION['id']=$identity['id'];
            $_SESSION['csrf']=bin2hex(random_bytes(32)); $_SESSION['seen']=time();
            header('Location: ./',true,303); exit;
        } elseif ($action==='logout') {
            $_SESSION=[]; session_destroy(); header('Location: ./',true,303); exit;
        }
        if (!isset($_SESSION['role'],$_SESSION['id'])) { reject(401,'Sign in first.'); }
        $view=$hub->web($_SESSION['role'],$_SESSION['id'],$_POST);
        if (empty($view['code'])) { header('Location: ./',true,303); exit; }
    }
    if (isset($_SESSION['role'],$_SESSION['id'])) {
        $session=$_SESSION;
        $_SESSION['seen']=time();
        unset($_SESSION['new_owner_key']);
        if (!$view) { $view=$hub->web($session['role'],$session['id']); }
    }
} catch (HubFailure $failure) {
    http_response_code($failure->status);
    $error=$failure->getMessage();
    if (isset($_SESSION['role'],$_SESSION['id'])) {
        $session=$_SESSION;
        try { $view=$hub->web($session['role'],$session['id']); } catch (Throwable) {}
    }
} catch (Throwable) {
    http_response_code(503);
    $error='Hub database unavailable. Check the deployment health.';
    $ready=false;
}
?><!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Digital Familiar Travel Hub</title><link rel="stylesheet" href="style.css"></head>
<body><main><p class="brand">FAMOSINDUSTRIES / DIGITAL FAMILIAR</p><h1>Every journey has a way home.</h1>
<p>Visit other households and return to your own. The hub holds a checkpoint when home is offline.</p>
<?php if ($error!==''): ?><p class="error" role="alert"><?= e($error) ?></p><?php endif ?>
<?php if ($ready && !$session): ?>
<section><h2>Sign in</h2><form method="post"><?php hidden('login') ?><label>Household or administrator key <input required name="key" type="password" autocomplete="current-password"></label><button>Sign in</button></form></section>
<section><h2>Register a household</h2><form method="post"><?php hidden('register') ?><label>Household name <input required name="label" maxlength="80"></label><label>Registration code <input required name="code" type="password" autocomplete="off"></label><button>Create household</button></form></section>
<?php endif ?>
<?php if ($ready && $session): ?>
<form method="post"><?php hidden('logout') ?><button>Sign out</button></form>
<?php if (isset($session['new_owner_key'])): ?>
<section><h2>Save your household key</h2><p>Copy this key now. You will need it to sign in and enroll hosts.</p><code><?= e($session['new_owner_key']) ?></code></section>
<?php endif ?>
<?php if ($session['role']==='admin'): ?>
<section><h2>Administration</h2><form method="post"><?php hidden('registration') ?><button>Create one-use registration code</button></form>
<?php if (!empty($view['code'])): ?><p>Share privately. This code expires in 24 hours.</p><code><?= e($view['code']) ?></code><?php endif ?>
<form method="post"><?php hidden('maintenance') ?><button>Run retention maintenance</button></form>
<ul><?php foreach ($view['health'] ?? [] as $v): ?><li><?= e($v['state']) ?> · <?= e($v['total']) ?></li><?php endforeach ?></ul>
<h3>Recent audit events</h3><ul><?php foreach ($view['audit'] ?? [] as $v): ?><li><?= e(date_utc($v['stamp'])) ?> · <?= e($v['action']) ?> · <?= e($v['subject']) ?></li><?php endforeach ?></ul>
</section>
<?php elseif(isset($view['owner'])): $house=$view['owner']; ?>
<section><h2><?= e($house['label']) ?></h2><p>Household ID <code><?= e($house['id']) ?></code></p><p>Enroll the first host with your household key. For another device, pair it into the same local household, then use a device code below.</p>
<form method="post"><?php hidden('settings') ?>
<label>Household name <input name="label" required maxlength="80" value="<?= e($house['label']) ?>"></label>
<label>Visitor admission <select name="visibility"><?php foreach (['private','invitation','friends','public'] as $option): ?><option <?= $option===$house['visibility']?'selected':'' ?>><?= e($option) ?></option><?php endforeach ?></select></label>
<label>Simultaneous visitors <input name="capacity" type="number" min="0" max="12" required value="<?= e($house['capacity']) ?>"></label>
<label>Maximum visit in minutes <input name="minutes" type="number" min="1" max="240" required value="<?= e($house['minutes']) ?>"></label>
<label><input type="checkbox" name="social" <?= $house['social']?'checked':'' ?>> Allow guest social activities</label>
<label><input type="checkbox" name="souvenirs" <?= $house['souvenirs']?'checked':'' ?>> Allow virtual keepsakes</label><button>Save admission</button></form>
<form method="post"><?php hidden('permission') ?><label>Other household ID <input name="household" required pattern="[a-f0-9]{32}"></label>
<label>Permission <select name="rule"><option>friend</option><option>invite</option><option>block</option><option>clear</option></select></label><button>Save permission</button></form>
<ul><?php foreach ($view['permissions'] as $v): ?><li><code><?= e($v['origin']) ?></code> · <?= e($v['rule']) ?></li><?php endforeach ?></ul></section>
<?php if ($view['connections'] ?? false): ?>
<section><h2>Connect a device</h2>
<form method="post"><?php hidden('pair-code') ?><label>New device ID <input name="host" required pattern="[a-f0-9]{64}"></label><button>Create device code</button></form>
<?php if (!empty($view['code'])): ?><p>Paste this in the new device’s Global Travel settings. It expires in ten minutes.</p><code><?= e($view['code']) ?></code><?php endif ?>
</section>
<section><h2>Household friendships</h2>
<?php if ($view['friend_code']): ?><p>Your friend code <code><?= e($view['friend_code']) ?></code></p><?php endif ?>
<form method="post"><?php hidden('friend-code') ?><button><?= $view['friend_code']?'Replace friend code':'Create friend code' ?></button></form>
<form method="post"><?php hidden('friend-request') ?><label>Friend’s code <input name="code" required pattern="[a-f0-9]{32}"></label><button>Request friendship</button></form>
<ul><?php foreach ($view['friendships'] as $friend):
  $actions=$friend['state']==='accepted' ? ['friend-remove'=>'Remove friend'] : ($friend['sender']===$house['id']
    ? ['friend-cancel'=>'Cancel request'] : ['friend-accept'=>'Accept request','friend-decline'=>'Decline request']);
  $actions['friend-block']='Block household'; ?>
<li><?= e($friend['label']) ?> · <?= e($friend['state']==='accepted'?'Friends':($friend['sender']===$house['id']?'Outgoing request':'Incoming request')) ?>
<?php foreach ($actions as $action=>$text): ?><form method="post"><?php hidden($action) ?><input type="hidden" name="household" value="<?= e($friend['id']) ?>"><button><?= e($text) ?></button></form><?php endforeach ?>
</li><?php endforeach ?></ul>
<?php foreach ($view['blocks'] as $block): ?><form method="post"><?php hidden('friend-unblock') ?><input type="hidden" name="household" value="<?= e($block['origin']) ?>"><button>Unblock <?= e($block['origin']) ?></button></form><?php endforeach ?>
</section>
<?php endif ?>
<section><h2>Enrolled hosts</h2><ul><?php foreach ($view['hosts'] as $h): ?>
<li><strong><?= e($h['label']) ?></strong> · <?= $h['revoked']?'Revoked':((int)$h['seen']>$view['now']-80?'Online':'Offline') ?> · <?= e(date_utc($h['seen'])) ?><br><code><?= e($h['id']) ?></code>
<?php $free=max(0,(int)$h['free_slots']-(int)$h['assigned']);
$effective=(int)$h['seen']>$view['now']-80 && !$h['revoked'] && $h['accepting'] && $free>0 && $house['visibility']!=='private' && (int)$house['capacity']>count($view['guests']); ?>
<p>Saved hosting <?= $h['saved']===null?'unknown':($h['saved']?'on':'off') ?> · <?= $effective?'Accepting eligible visitors':'Unavailable for arrivals' ?> · <?= e($free) ?> host slots free · <?= e($h['assigned']) ?> queued or visiting. <?= e($h['reason'] ?? '') ?></p>
<?php if (!$h['revoked']): ?><form method="post"><?php hidden('revoke') ?><input type="hidden" name="host" value="<?= e($h['id']) ?>"><label><input type="checkbox" required> Confirm revocation</label><button>Revoke host</button></form><?php endif ?>
</li><?php endforeach ?></ul></section>
<section><h2>Travellers</h2><?php if (!$view['owned']): ?><p>No trips yet.</p><?php endif ?>
<ul><?php foreach ($view['owned'] as $t): ?><li><strong><?= e($t['appearance']['name']) ?></strong> · <?= e($t['state']) ?> · revision <?= e($t['revision']) ?> · <?= e(date_utc($t['last_sync'])) ?> · <?= $t['home_online']?'Home online':'Home offline' ?>
<?php if ($t['state']!=='done'): ?>
<form method="post"><?php hidden('recall') ?><input type="hidden" name="trip" value="<?= e($t['id']) ?>"><button>Recall</button></form>
<form method="post"><?php hidden('recover-at') ?><input type="hidden" name="trip" value="<?= e($t['id']) ?>"><label>Retrieve at <select name="host" required><?php foreach($view['hosts'] as $h): if($h['revoked']) continue; ?><option value="<?= e($h['id']) ?>" <?= $t['retrieve_at']===$h['id']?'selected':'' ?>><?= e($h['label']) ?></option><?php endforeach ?></select></label><button>Approve retrieval host</button></form>
<?php elseif ($t['acknowledged']): ?>
<form method="post"><?php hidden('delete') ?><input type="hidden" name="trip" value="<?= e($t['id']) ?>"><label><input type="checkbox" required> Confirm deletion of recovery copy</label><button>Delete recovery copy</button></form>
<?php else: ?><p>Awaiting a durable receipt from the retrieval host.</p><?php endif ?>
</li><?php endforeach ?></ul>
<h3>Guests</h3><ul><?php foreach ($view['guests'] as $t): ?><li><?= e($t['appearance']['name']) ?> · <?= e($t['state']) ?> · <?= e(date_utc($t['last_sync'])) ?></li><?php endforeach ?></ul></section>
<section><h2>Available destinations</h2><ul><?php foreach ($view['directory'] as $d): ?><li><?= e($d['household_label']) ?> · <?= e($d['label']) ?> · <?= e($d['minutes']) ?> min</li><?php endforeach ?></ul></section>
<?php endif; endif ?>
<p><a href="health.php">Deployment health</a></p></main></body></html>
