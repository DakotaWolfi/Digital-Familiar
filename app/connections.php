<?php
declare(strict_types=1);

trait Connections
{
    private function makeDeviceCode(string $household,array $action): string
    {
        if (!$this->hasOptionalTable('device_pairings')) { reject(503,'connections-schema-required'); }
        $host=ident($action['host'] ?? null,64);
        if ($this->host($host)) { reject(409,'host-already-enrolled'); }
        $realm=$this->one('SELECT realm_fingerprint FROM households WHERE id=?',[$household]);
        if (empty($realm['realm_fingerprint'])) { reject(409,'enroll-first-host'); }
        $this->write('DELETE FROM device_pairings WHERE household=? AND expires<=?',[$household,$this->now]);
        $open=(int)$this->one('SELECT COUNT(*) AS n FROM device_pairings WHERE household=? AND used=0',[$household])['n'];
        if ($open>=8) { reject(409,'too-many-device-codes'); }
        $this->write('DELETE FROM device_pairings WHERE household=? AND host=? AND used=0',[$household,$host]);
        $code=bin2hex(random_bytes(32));
        $this->write('INSERT INTO device_pairings(secret,household,host,expires) VALUES(?,?,?,?)',
            [$this->hash($code),$household,$host,$this->now+600]);
        $this->audit($household,'device-code',$host);
        return $code;
    }

    private function redeemDeviceCode(array $a,string $token): array
    {
        if (!$this->hasOptionalTable('device_pairings')) { reject(503,'connections-schema-required'); }
        $pack=$this->one('SELECT household,host,expires,used FROM device_pairings WHERE secret=?',[$this->hash($token)]);
        $host=ident($a['host'] ?? null,64);
        if (!$pack || !hash_equals($pack['host'],$host) || (int)$pack['expires']<=$this->now) {
            reject(403,'device-code-unavailable');
        }
        $key=ident($a['host_key'] ?? null,64);
        if ((int)$pack['used']!==0) {
            // A lost response may be retried only by the same bound device with
            // the same independently generated credential.
            $known=$this->hostSecret($key);
            if (!$known || $known['revoked'] || $known['id']!==$host || $known['household']!==$pack['household']) {
                reject(403,'device-code-unavailable');
            }
        }
        $result=$this->enrollHost($a,$pack['household']);
        $this->write('UPDATE device_pairings SET used=? WHERE secret=? AND used=0',[$this->now,$this->hash($token)]);
        return $result;
    }

    private function relatedAsFriends(string $left,string $right): bool
    {
        if (!$this->hasOptionalTable('household_friends')) { return false; }
        $pair=[$left,$right]; sort($pair,SORT_STRING);
        return $this->one("SELECT a FROM household_friends WHERE a=? AND b=? AND state='accepted'",
            $pair)!==null;
    }

    private function friendshipBlocked(string $left,string $right): bool
    {
        return $this->one("SELECT destination FROM permissions WHERE rule='block' AND
            ((destination=? AND origin=?) OR (destination=? AND origin=?))",[$left,$right,$right,$left])!==null;
    }

    private function friendsView(string $id): array
    {
        if (!$this->hasOptionalTable('household_friends') || !$this->hasOptionalTable('household_friend_codes')) {
            return ['friend_code'=>'','friendships'=>[],'blocks'=>[],'connections'=>false];
        }
        $rows=$this->all("SELECT h.id,h.label,f.sender,f.state FROM household_friends f
            JOIN households h ON h.id=CASE WHEN f.a=? THEN f.b ELSE f.a END
            WHERE (f.a=? OR f.b=?) AND f.state<>'closed' ORDER BY f.changed DESC LIMIT 64",[$id,$id,$id]);
        $friends=[];
        foreach ($rows as $row) {
            if (!$this->friendshipBlocked($id,$row['id'])) { $friends[]=$row; }
        }
        return ['friend_code'=>$this->one('SELECT code FROM household_friend_codes WHERE household=?',[$id])['code'] ?? '',
            'friendships'=>$friends,'blocks'=>$this->all("SELECT origin FROM permissions WHERE destination=? AND rule='block' ORDER BY origin",[$id]),
            'connections'=>true];
    }

    private function manageFriend(string $id,string $operation,array $a): void
    {
        if (!$this->hasOptionalTable('household_friends') || !$this->hasOptionalTable('household_friend_codes')) {
            reject(503,'connections-schema-required');
        }
        if ($operation==='friend-code') {
            $this->write('INSERT INTO household_friend_codes(household,code) VALUES(?,?) ON DUPLICATE KEY UPDATE code=VALUES(code)',
                [$id,bin2hex(random_bytes(16))]);
            return;
        }
        $other=$operation==='friend-request'
            ? ($this->one('SELECT household FROM household_friend_codes WHERE code=?',[ident($a['code'] ?? null,32)])['household'] ?? '')
            : ident($a['household'] ?? null,32);
        if ($other==='' || $other===$id || !$this->one('SELECT id FROM households WHERE id=?',[$other])) {
            reject(404,'friend-unavailable');
        }
        $pair=[$id,$other]; sort($pair,SORT_STRING);
        [$left,$right]=$pair;
        $current=$this->one('SELECT sender,state,changed FROM household_friends WHERE a=? AND b=?',[$left,$right]);
        $state=$current['state'] ?? '';
        switch ($operation) {
            case 'friend-request':
                if ($this->friendshipBlocked($id,$other)) { reject(404,'friend-unavailable'); }
                if ($state==='pending' || $state==='accepted') { return; }
                if ($state==='closed' && (int)$current['changed']>$this->now-86400) { reject(409,'friend-request-cooldown'); }
                foreach ([$id,$other] as $party) {
                    $count=(int)$this->one("SELECT COUNT(*) AS n FROM household_friends WHERE (a=? OR b=?) AND
                        (state<>'closed' OR changed>?)",[$party,$party,$this->now-86400])['n'];
                    if ($count>=64) { reject(409,'friend-request-limit'); }
                }
                $this->write("INSERT INTO household_friends(a,b,sender,state,changed) VALUES(?,?,?,'pending',?)
                    ON DUPLICATE KEY UPDATE sender=VALUES(sender),state='pending',changed=VALUES(changed)",[$left,$right,$id,$this->now]);
                break;
            case 'friend-accept':
                if ($state==='accepted') { return; }
                if ($state!=='pending' || $current['sender']===$id || $this->friendshipBlocked($id,$other)) { reject(409,'friend-request-unavailable'); }
                $this->write("UPDATE household_friends SET state='accepted',changed=? WHERE a=? AND b=?",[$this->now,$left,$right]);
                break;
            case 'friend-block':
                $this->write("INSERT INTO permissions(destination,origin,rule) VALUES(?,?,'block')
                    ON DUPLICATE KEY UPDATE rule='block'",[$id,$other]);
                // The explicit block overrides public hosting and any legacy grants.
                $this->write("UPDATE trips SET recall=1 WHERE ((destination_household=? AND owner=?) OR
                    (destination_household=? AND owner=?)) AND state IN ('queued','visiting')",[$id,$other,$other,$id]);
                if ($state==='') { break; }
                $this->write("UPDATE household_friends SET state='closed',changed=? WHERE a=? AND b=?",[$this->now,$left,$right]);
                break;
            case 'friend-unblock':
                $this->write("DELETE FROM permissions WHERE destination=? AND origin=? AND rule='block'",[$id,$other]);
                break;
            case 'friend-decline': case 'friend-cancel': case 'friend-remove':
                if ($state==='' || $state==='closed') { return; }
                $allowed=match($operation) {
                    'friend-decline' => $state==='pending' && $current['sender']!==$id,
                    'friend-cancel' => $state==='pending' && $current['sender']===$id,
                    default => $state==='accepted',
                };
                if (!$allowed) { reject(409,'friend-request-unavailable'); }
                $this->write("UPDATE household_friends SET state='closed',changed=? WHERE a=? AND b=?",[$this->now,$left,$right]);
                break;
            default:
                reject(400,'invalid-action');
        }
        $this->audit($id,$operation,$other);
    }
}
