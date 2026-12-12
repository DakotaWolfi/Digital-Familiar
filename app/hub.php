<?php
declare(strict_types=1);
require_once __DIR__ . '/bootstrap.php';
require_once __DIR__ . '/connections.php';

final class Hub
{
    use Connections;

    private int $now;
    private array $optionalTables=[];

    private function hasOptionalTable(string $name): bool
    {
        if (!array_key_exists($name,$this->optionalTables)) {
            try {
                $this->one('SELECT 1 FROM ' . $name . ' LIMIT 0');
                $this->optionalTables[$name]=true;
            } catch (PDOException $error) {
                if ($error->getCode()!=='42S02') { throw $error; }
                $this->optionalTables[$name]=false;
            }
        }
        return $this->optionalTables[$name];
    }
    public function __construct(private PDO $db, private array $cfg) {}

    private function supportsExperiences(string $host): bool
    {
        return $this->hasOptionalTable('host_admission') &&
            $this->one("SELECT host FROM host_admission WHERE host=? AND reason LIKE 'v048:%'",[$host])!==null;
    }

    private function one(string $sql, array $a=[]): ?array { return row($this->db,$sql,$a); }
    private function all(string $sql, array $a=[]): array { return rows($this->db,$sql,$a); }
    private function write(string $sql, array $a=[]): void { query($this->db,$sql,$a); }
    private function hash(string $value): string { return token_hash($value,$this->cfg); }
    private function audit(string $actor,string $action,string $subject): void
    {
        $this->write('INSERT INTO audit(stamp,actor,action,subject) VALUES(?,?,?,?)',[$this->now,$actor,$action,$subject]);
    }
    private function locked(callable $work): array
    {
        $this->db->beginTransaction();
        try {
            $v=$this->one('SELECT schema_version FROM hub_meta WHERE id=1 FOR UPDATE');
            if ((int)($v['schema_version'] ?? 0) !== HUB_VERSION) { reject(503,'schema-required'); }
            $this->now=(int)$this->one('SELECT UNIX_TIMESTAMP() AS stamp')['stamp'];
            if (($this->cfg['recovery_hold'] ?? false) === true) { reject(503,'recovery-hold'); }
            $this->sweep();
            $result=$work();
            $this->db->commit();
            return $result;
        } catch (Throwable $e) {
            if ($this->db->inTransaction()) { $this->db->rollBack(); }
            throw $e;
        }
    }
    private function sweep(): void
    {
        $expired=$this->all(
            "SELECT id FROM trips WHERE (state='visiting' AND lease<=?) OR
             (state='queued' AND (direction_set<=? OR visit_until<=? OR recall=1)) LIMIT 30",
            [$this->now,$this->now-180,$this->now]
        );
        foreach ($expired as $trip) {
            $this->waiting($trip['id']);
            $this->audit('hub','recovered',$trip['id']);
        }
    }
    private function waiting(string $id): void
    {
        $this->write("UPDATE trips SET state='waiting',epoch=epoch+1,revision=revision+1,instance=NULL,lease=0 WHERE id=?",[$id]);
    }
    private function purge(): void
    {
        $days=max(1,min(90,(int)($this->cfg['retention_days'] ?? 14)));
        $this->write('UPDATE trips SET secret=NULL,checkpoint=NULL,projection=? WHERE ack_at<? AND secret IS NOT NULL LIMIT 100',
            [$this->archivedProjection(),$this->now-$days*86400]);
        $this->write('DELETE FROM audit WHERE stamp<? LIMIT 100',[$this->now-90*86400]);
        $this->write('DELETE FROM rate_windows WHERE bucket<? LIMIT 100',[intdiv($this->now,60)-1440]);
        $this->write('DELETE FROM registration_codes WHERE expires<? LIMIT 100',[$this->now-86400]);
    }
    private function archivedProjection(): string
    {
        return js(['name'=>'Former traveller','species'=>'wolf','appearance'=>'silver wolf','palette'=>(object)[]]);
    }
    private function owner(string $token): ?array
    {
        return $this->one('SELECT id,label,visibility,capacity,minutes,social,souvenirs FROM households WHERE secret=?',[$this->hash($token)]);
    }
    private function hostSecret(string $token): ?array
    {
        return $this->one('SELECT id,household,revoked FROM hosts WHERE secret=?',[$this->hash($token)]);
    }
    private function host(string $id): ?array
    {
        return $this->one('SELECT id,label,household,seen,free_slots,accepting,revoked FROM hosts WHERE id=?',[$id]);
    }
    private function ownHome(string $id,string $household): bool
    {
        $h=$this->host($id);
        return $h && !$h['revoked'] && $h['household']===$household;
    }
    public function api(array $a,string $token): array
    {
        return $this->locked(function() use ($a,$token) {
            $op=$a['op'] ?? '';
            if ($op==='register') { return $this->register($a,$token); }
            if ($op==='enroll') { return $this->enroll($a,$token); }
            if ($op==='pair-device') { return $this->redeemDeviceCode($a,$token); }
            $host=$this->hostSecret($token);
            if (!$host || $host['revoked']) { reject(401,'host-authentication-required'); }
            return match($op) {
                'publish' => $this->publish($host,$a),
                'directory' => $this->directoryView($host['household']),
                'experience','experience-status' => $this->experience($host,$op,$a),
                'poll' => $this->poll($host),
                'depart' => $this->depart($host,$a),
                'cancel' => $this->cancel($host,$a),
                'lease' => $this->lease($host,$a),
                'surrender' => $this->surrender($host,$a),
                'gesture' => $this->gesture($host,$a),
                'recall','recover-at' => $this->ownerTrip($host['household'],$host['id'],$op,$a),
                'return-data' => $this->returnData($host,$a),
                'commit-return' => $this->commitReturn($host,$a),
                'ack-return' => $this->ackReturn($host,$a),
                default => reject(404,'unknown-operation'),
            };
        });
    }
    private function register(array $a,string $token): array
    {
        $registration=ident($a['code'] ?? null,64);
        $title=label($a['label'] ?? null);
        $old=$this->owner($token);
        $code=$this->one('SELECT expires,used FROM registration_codes WHERE secret=?',[$this->hash($registration)]);
        if ($old && $code && $code['used']===$old['id']) { return ['household'=>$old['id']]; }
        if (!$code || $code['used']!==null || (int)$code['expires'] <= $this->now || $old) {
            reject(403,'registration-code-unavailable');
        }
        $id=bin2hex(random_bytes(16));
        $this->write('INSERT INTO households(id,label,secret,created) VALUES(?,?,?,?)',[$id,$title,$this->hash($token),$this->now]);
        $this->write('UPDATE registration_codes SET used=? WHERE secret=?',[$id,$this->hash($registration)]);
        $this->audit($id,'registered',$id);
        return ['household'=>$id];
    }
    private function enroll(array $a,string $token): array
    {
        $o=$this->owner($token);
        if (!$o) { reject(401,'owner-authentication-required'); }
        return $this->enrollHost($a,$o['id']);
    }
    private function enrollHost(array $a,string $household): array
    {
        $id=ident($a['host'] ?? null,64);
        $label=label($a['label'] ?? null);
        $secret=$this->hash(ident($a['host_key'] ?? null,64));
        $realm=ident($a['realm'] ?? null,64);
        $known=$this->one('SELECT realm_fingerprint FROM households WHERE id=?',[$household])['realm_fingerprint'];
        if ($known===null) {
            if ($this->one('SELECT id FROM households WHERE realm_fingerprint=?',[$realm])) { reject(409,'household-already-bound'); }
            $this->write('UPDATE households SET realm_fingerprint=? WHERE id=?',[$realm,$household]);
        } elseif (!hash_equals($known,$realm)) {
            reject(409,'pair-household-hosts-first');
        }
        $old=$this->one('SELECT household,secret,revoked FROM hosts WHERE id=?',[$id]);
        if ($old) {
            if ($old['household']!==$household || !hash_equals($old['secret'],$secret) || $old['revoked']) {
                reject(409,'host-already-enrolled');
            }
        } else {
            $count=(int)$this->one('SELECT COUNT(*) AS n FROM hosts WHERE household=? AND revoked=0',[$household])['n'];
            if ($count>=24) { reject(409,'host-limit'); }
            $this->write('INSERT INTO hosts(id,household,label,secret) VALUES(?,?,?,?)',[$id,$household,$label,$secret]);
            $this->audit($household,'enrolled',$id);
        }
        return ['household'=>$household];
    }
    private function publish(array $host,array $a): array
    {
        $free=integer($a['free'] ?? null,0,64);
        $title=label($a['label'] ?? null);
        if (!is_bool($a['accepting'] ?? null)) { reject(400,'invalid-admission'); }
        $online=($a['offline'] ?? null)===true ? 0 : $this->now;
        $this->write('UPDATE hosts SET seen=?,accepting=?,free_slots=?,label=? WHERE id=?',
            [$online,(int)($online>0 && $a['accepting']),$online>0 ? $free : 0,$title,$host['id']]);
        $saved=($a['saved_accepting'] ?? $a['accepting'])===true;
        $reported=$a['admission_reason'] ?? '';
        $reason=is_string($reported) ? substr(preg_replace('/[^a-zA-Z0-9 .,_-]/',' ',$reported),0,155) : '';
        if (isset($a['saved_accepting']) && is_bool($a['saved_accepting'])) { $reason='v048:' . $reason; }
        if ($this->hasOptionalTable('host_admission')) {
            $this->write('INSERT INTO host_admission(host,saved,reason) VALUES(?,?,?) ON DUPLICATE KEY UPDATE saved=VALUES(saved),reason=VALUES(reason)',
                [$host['id'],(int)$saved,$reason]);
        }
        $policy=$this->one('SELECT visibility,capacity FROM households WHERE id=?',[$host['household']]);
        $assigned=$this->one("SELECT COUNT(*) AS n,COALESCE(SUM(destination=?),0) AS local_count FROM trips
            WHERE destination_household=? AND state IN ('queued','visiting')",[$host['id'],$host['household']]);
        $hostFree=max(0,$free-(int)$assigned['local_count']);
        $houseFree=max(0,(int)$policy['capacity']-(int)$assigned['n']);
        $reason=match (true) {
            $online===0 || !$a['accepting'] => 'host-disabled',
            $policy['visibility']==='private' => 'household-private',
            $houseFree===0 => 'household-full',
            $hostFree===0 => 'host-full',
            default => '',
        };
        return ['now'=>$this->now,'admission'=>['accepting'=>$reason==='',
            'free'=>$reason==='' ? min($hostFree,$houseFree) : 0,'reason'=>$reason]];
    }
    private function directoryView(string $owner): array
    {
        $homes=$this->all('SELECT id FROM hosts WHERE household=? AND revoked=0 ORDER BY id',[$owner]);
        return ['destinations'=>$this->directory($owner),'homes'=>array_column($homes,'id')];
    }
    private function permitsHousehold(string $destination,string $origin): ?array
    {
        if ($destination===$origin) { return null; }
        $house=$this->one('SELECT visibility,capacity FROM households WHERE id=?',[$destination]);
        if (!$house || (int)$house['capacity']===0 || $house['visibility']==='private') { return null; }
        $rule=$this->one('SELECT rule FROM permissions WHERE destination=? AND origin=?',[$destination,$origin])['rule'] ?? '';
        $friend=$rule==='friend' || $this->relatedAsFriends($destination,$origin);
        if ($rule==='block' || $this->hasOptionalTable('household_friends') && $this->friendshipBlocked($destination,$origin) ||
            $rule!=='invite' && $house['visibility']!=='public' && !($house['visibility']==='friends' && $friend)) { return null; }
        return $house;
    }
    private function admits(array $dest,string $origin): bool
    {
        if (!$dest['accepting'] || $dest['revoked'] || (int)$dest['seen'] <= $this->now-80 || (int)$dest['free_slots'] <= 0) { return false; }
        $d=$this->permitsHousehold($dest['household'],$origin);
        if (!$d) { return false; }
        $n=$this->one("SELECT COUNT(*) AS n, COALESCE(SUM(destination=?),0) AS local_count
            FROM trips WHERE destination_household=? AND state IN ('queued','visiting')",[$dest['id'],$dest['household']]);
        return (int)$n['n'] < (int)$d['capacity'] && (int)$n['local_count'] < (int)$dest['free_slots'];
    }
    private function directory(string $origin): array
    {
        $friendSQL=$this->hasOptionalTable('household_friends') ?
            " OR f.visibility='friends' AND EXISTS (SELECT 1 FROM household_friends r
                WHERE r.a=LEAST(f.id,?) AND r.b=GREATEST(f.id,?) AND r.state='accepted')" : '';
        $args=[$origin,$origin,$this->now-80];
        if ($friendSQL!=='') { $args[]=$origin; $args[]=$origin; }
        $potential=$this->all("SELECT h.id,h.label,h.household,h.seen,h.free_slots,h.accepting,h.revoked,
            f.label AS household_label,f.minutes,f.social FROM hosts h JOIN households f ON h.household=f.id
            LEFT JOIN permissions p ON p.destination=f.id AND p.origin=?
            WHERE h.household<>? AND h.accepting=1 AND h.revoked=0 AND h.seen>? AND
              (f.visibility='public' OR f.visibility='friends' AND p.rule='friend' OR
              f.visibility IN ('friends','invitation') AND p.rule='invite' $friendSQL)
            ORDER BY f.label,h.label LIMIT 100",$args);
        $result=[];
        foreach ($potential as $host) {
            if ($this->admits($host,$origin)) {
                $result[]=['host'=>$host['id'],'label'=>$host['label'],'household'=>$host['household'],
                    'household_label'=>$host['household_label'],'minutes'=>(int)$host['minutes'],'social'=>(bool)$host['social']];
            }
        }
        return $result;
    }
    private function safeTrip(array $t,bool $owner): array
    {
        $public=json_decode($t['projection'],true,8,JSON_THROW_ON_ERROR);
        $public['palette']=(object)($public['palette'] ?? []);
        $view=['id'=>$t['id'],'state'=>$t['state'],'destination'=>$t['destination'],'revision'=>(int)$t['revision'],
            'epoch'=>(int)$t['epoch'],'last_sync'=>(int)$t['last_sync'],'now'=>$this->now,'until'=>(int)$t['visit_until'],
            'recall'=>(bool)$t['recall'],'appearance'=>$public,'acknowledged'=>$t['ack_at']!==null];
        if (!$owner) {
            // The profile is optional. Only share a publicly listed origin label.
            $origin=$this->one("SELECT label FROM households WHERE id=? AND visibility='public'",[$t['owner']]);
            if ($origin) { $view['origin_label']=$origin['label']; }
            $guestPolicy=$this->one('SELECT social,souvenirs FROM households WHERE id=?',[$t['destination_household']]);
            $view['social']=(bool)($guestPolicy['social'] ?? false);
            $view['souvenirs']=(bool)($guestPolicy['souvenirs'] ?? false);
            if ($view['social'] && $t['ack_at']===null && $this->hasOptionalTable('visitor_receipts') && $this->supportsExperiences($t['home'])) {
                $view['familiar']=$t['familiar'];
                $view['experiences']=true;
            }
        }
        if ($owner) {
            $view+=['familiar'=>$t['familiar'],'source'=>$t['source'],'home'=>$t['home'],
                'retrieve_at'=>$t['recovery'] ?? $t['home'],'claimed_by'=>$t['claimed_by'] ?? '',
                'home_online'=>(int)($this->host($t['home'])['seen'] ?? 0)>$this->now-80];
        }
        return $view;
    }
    private function trip(array $a): array
    {
        $t=$this->one('SELECT * FROM trips WHERE id=?',[ident($a['id'] ?? null,32)]);
        if (!$t) { reject(404,'unknown-trip'); }
        return $t;
    }
    private function poll(array $host): array
    {
        $owner=$this->all("SELECT * FROM trips WHERE owner=? AND (state<>'done' OR ack_at IS NULL OR ack_at>?)
            ORDER BY state='done',last_sync DESC LIMIT 80",[$host['household'],$this->now-86400]);
        $guest=$this->all("SELECT * FROM trips WHERE destination=? AND state IN ('queued','visiting') ORDER BY direction_set LIMIT 48",[$host['id']]);
        return ['owned'=>array_map(fn($t)=>$this->safeTrip($t,true),$owner),
            'offers'=>array_map(fn($t)=>$this->safeTrip($t,false),$guest),'now'=>$this->now];
    }
    private function projection(mixed $p): string
    {
        if (!is_array($p) || array_diff(array_keys($p),['name','species','appearance','palette'])) { reject(400,'invalid-projection'); }
        $species=$p['species'] ?? '';
        if (!in_array($species,['wolf','cat','fox','dragon'],true)) { reject(400,'invalid-projection'); }
        $palette=$p['palette'] ?? [];
        if (!is_array($palette) || count($palette)>8) { reject(400,'invalid-projection'); }
        $colors=[];
        foreach ($palette as $role=>$color) {
            if (!in_array($role,['base','light','dark','ear','nose','eye','mark','collar'],true) ||
                !is_string($color) || !preg_match('/^#[a-fA-F0-9]{6}$/D',$color)) { reject(400,'invalid-projection'); }
            $colors[$role]=$color;
        }
        return js(['name'=>label($p['name'] ?? null),'species'=>$species,'appearance'=>label($p['appearance'] ?? null),'palette'=>(object)$colors]);
    }
    private function depart(array $h,array $a): array
    {
        $id=ident($a['id'] ?? null,32);
        $f=ident($a['familiar'] ?? null,32);
        $home=ident($a['home'] ?? null,64);
        $target=ident($a['destination'] ?? null,64);
        $epoch=integer($a['epoch'] ?? null,1,9007199254740000);
        $minutes=integer($a['minutes'] ?? null,1,240);
        $projection=$this->projection($a['appearance'] ?? null);
        $secret=$a['snapshot'] ?? '';
        if (!is_string($secret) || strlen($secret)>1750000 || strlen($secret)<64 || base64_decode($secret,true)===false) {
            reject(400,'invalid-checkpoint');
        }
        if ($this->one('SELECT id FROM cancelled_departures WHERE id=?',[$id])) { reject(409,'departure-cancelled'); }
        $old=$this->one('SELECT * FROM trips WHERE id=?',[$id]);
        if ($old) {
            if ($old['source']!==$h['id'] || $old['familiar']!==$f || $old['destination']!==$target || $old['home']!==$home ||
                $old['secret']!==null && !hash_equals($old['secret'],$secret)) { reject(409,'trip-conflict'); }
            return $this->safeTrip($old,true);
        }
        if (!$this->ownHome($home,$h['household'])) { reject(409,'enroll-home-first'); }
        $dest=$this->host($target);
        if (!$dest || !$this->admits($dest,$h['household'])) { reject(409,'destination-unavailable'); }
        $last=$this->one('SELECT MAX(epoch) AS epoch FROM trips WHERE familiar=? AND owner=?',[$f,$h['household']]);
        if ((int)$last['epoch']>$epoch || $this->one('SELECT id FROM trips WHERE active_familiar=?',[$f])) {
            reject(409,'familiar-already-travelling-or-stale');
        }
        $count=(int)$this->one("SELECT COUNT(*) AS n FROM trips WHERE owner=? AND (state<>'done' OR ack_at IS NULL)",[$h['household']])['n'];
        if ($count>=32) { reject(409,'active-trip-limit'); }
        $policy=$this->one('SELECT minutes FROM households WHERE id=?',[$dest['household']]);
        $until=$this->now+60*min($minutes,(int)$policy['minutes']);
        $this->write("INSERT INTO trips(id,familiar,active_familiar,owner,source,home,destination,destination_household,
            state,epoch,secret,projection,direction_set,visit_until,last_sync) VALUES(?,?,?,?,?,?,?,?,'queued',?,?,?,?,?,?)",
            [$id,$f,$f,$h['household'],$h['id'],$home,$target,$dest['household'],$epoch,$secret,$projection,$this->now,$until,$this->now]);
        $this->audit($h['id'],'departed',$id);
        return $this->safeTrip($this->trip(['id'=>$id]),true);
    }
    private function cancel(array $h,array $a): array
    {
        $id=ident($a['id'] ?? null,32);
        $t=$this->one('SELECT source FROM trips WHERE id=?',[$id]);
        if ($t) {
            if ($t['source']!==$h['id']) { reject(404,'unknown-trip'); }
            return ['cancelled'=>false];
        }
        $old=$this->one('SELECT source FROM cancelled_departures WHERE id=?',[$id]);
        if ($old && $old['source']!==$h['id']) { reject(409,'trip-conflict'); }
        if (!$old) { $this->write('INSERT INTO cancelled_departures(id,source) VALUES(?,?)',[$id,$h['id']]); }
        return ['cancelled'=>true];
    }
    private function lease(array $h,array $a): array
    {
        $t=$this->trip($a);
        $instance=ident($a['instance'] ?? null,32);
        $epoch=integer($a['epoch'] ?? null,1,9007199254740000);
        $serial=integer($a['serial'] ?? null,1,9007199254740000);
        if ($t['destination']!==$h['id']) { reject(404,'unknown-trip'); }
        if ($t['state']==='queued') {
            $target=$this->host($h['id']);
            if ($t['recall'] || !$target || !$target['accepting'] || !$this->permitsHousehold($target['household'],$t['owner']) || (int)$t['visit_until']<=$this->now ||
                (int)$t['epoch']!==$epoch || $serial!==1) { reject(409,'offer-unavailable'); }
            $this->write("UPDATE trips SET state='visiting',epoch=epoch+1,instance=?,lease=?,serial=1,last_sync=?,revision=revision+1 WHERE id=?",
                [$instance,min($this->now+45,(int)$t['visit_until']),$this->now,$t['id']]);
            $this->audit($h['id'],'arrived',$t['id']);
        } else {
            if ($t['state']!=='visiting' || $t['instance']!==$instance || (int)$t['lease']<=$this->now) { reject(409,'lease-fenced'); }
            if ($serial===(int)$t['serial'] && ($epoch===(int)$t['epoch'] || $serial===1 && $epoch===(int)$t['epoch']-1)) {
                return $this->leaseView($t);
            }
            if ($epoch!==(int)$t['epoch'] || $serial!==(int)$t['serial']+1) { reject(409,'stale-revision'); }
            if (!$this->permitsHousehold($t['destination_household'],$t['owner'])) {
                $this->write('UPDATE trips SET recall=1 WHERE id=?',[$t['id']]);
                $t['recall']=true;
            }
            $next=$this->checkpoint($a['event'] ?? null,$t);
            $until=$t['recall'] ? (int)$t['lease'] : min($this->now+45,(int)$t['visit_until']);
            $this->write('UPDATE trips SET lease=?,serial=?,last_sync=?,revision=revision+1,checkpoint=? WHERE id=?',
                [$until,$serial,$this->now,$next,$t['id']]);
        }
        return $this->leaseView($this->trip(['id'=>$t['id']]));
    }
    private function checkpoint(mixed $event,array $trip,bool $gesture=false): ?string
    {
        if ($event===null) { return $trip['checkpoint']; }
        if (!in_array($event,['explored','rested','shared-play'],true) && !($gesture && in_array($event,['met-residents','souvenir'],true))) { reject(400,'invalid-guest-event'); }
        if ($event==='shared-play' && !$this->one('SELECT social FROM households WHERE id=?',[$trip['destination_household']])['social']) {
            reject(403,'guest-social-disabled');
        }
        $events=$trip['checkpoint']!==null ? $this->unseal($trip['checkpoint']) : [];
        if (count(array_filter($events,'is_string'))<($gesture ? 36 : 30) && ($events[count($events)-1] ?? '')!==$event) { $events[]=$event; }
        return $this->sealEvents($events);
    }
    private function sealEvents(array $events): string
    {
        $nonce=random_bytes(SODIUM_CRYPTO_SECRETBOX_NONCEBYTES);
        return base64_encode($nonce.sodium_crypto_secretbox(js($events),$nonce,hex2bin($this->cfg['encryption_key'])));
    }
    private function unseal(string $value): array
    {
        $binary=base64_decode($value,true);
        $length=SODIUM_CRYPTO_SECRETBOX_NONCEBYTES;
        if ($binary===false || strlen($binary)<=$length) { reject(503,'checkpoint-locked'); }
        $decoded=sodium_crypto_secretbox_open(substr($binary,$length),substr($binary,0,$length),hex2bin($this->cfg['encryption_key']));
        if ($decoded===false) { reject(503,'checkpoint-locked'); }
        return json_decode($decoded,true,8,JSON_THROW_ON_ERROR);
    }
    private function gesture(array $h,array $a): array
    {
        $t=$this->trip($a);
        $event=ident($a['event_id'] ?? null,32);
        $instance=ident($a['instance'] ?? null,32);
        $kind=$a['event'] ?? '';
        if ($t['destination']!==$h['id']) { reject(404,'unknown-trip'); }
        if (!in_array($kind,['met-residents','souvenir'],true)) { reject(400,'invalid-gesture'); }
        $last=$this->one('SELECT action FROM gestures WHERE trip=? AND id=?',[$t['id'],$event]);
        if ($last && $last['action']===$kind) {
            return ['recorded'=>true,'revision'=>(int)$t['revision']];
        }
        if ($t['state']!=='visiting' || $t['recall'] || (int)$t['lease']<=$this->now || $t['instance']!==$instance ||
            (int)$t['epoch']!==integer($a['epoch'] ?? null,1,9007199254740000)) { reject(409,'lease-fenced'); }
        $policy=$this->one('SELECT social,souvenirs FROM households WHERE id=?',[$t['destination_household']]);
        if (!$policy[$kind==='souvenir'?'souvenirs':'social']) { reject(403,'guest-interaction-disabled'); }
        $count=$this->one("SELECT COUNT(*) AS n,COALESCE(MAX(stamp),0) AS last,
            COALESCE(SUM(action='souvenir'),0) AS gifts FROM gestures WHERE trip=?",[$t['id']]);
        if ((int)$count['n']>=5 || (int)$count['last']>$this->now-10 ||
            $kind==='souvenir' && (int)$count['gifts']>0) { reject(409,'guest-interaction-cooldown'); }
        $checkpoint=$this->checkpoint($kind,$t,true);
        $this->write('INSERT INTO gestures(trip,id,action,stamp) VALUES(?,?,?,?)',[$t['id'],$event,$kind,$this->now]);
        $this->write('UPDATE trips SET checkpoint=?,last_sync=?,revision=revision+1 WHERE id=?',[$checkpoint,$this->now,$t['id']]);
        return ['recorded'=>true,'revision'=>(int)$t['revision']+1];
    }

    private function experience(array $host,string $op,array $a): array
    {
        $trip=$this->trip($a);
        if ($trip['destination']!==$host['id']) { reject(404,'unknown-trip'); }
        $id=ident($a['event_id'] ?? null,32);
        if (!$this->hasOptionalTable('visitor_receipts')) { reject(503,'schema-required'); }
        if ($this->one('SELECT id FROM visitor_receipts WHERE trip=? AND id=?',[$trip['id'],$id])) {
            return ['recorded'=>true,'final'=>true];
        }
        $lease=$trip['state']==='visiting' && !$trip['recall'] && (int)$trip['lease']>$this->now &&
            $this->permitsHousehold($trip['destination_household'],$trip['owner']);
        if ($op==='experience-status') { return ['recorded'=>false,'final'=>!$lease || !$this->supportsExperiences($trip['home'])]; }
        if (!$this->supportsExperiences($trip['home'])) { reject(409,'compatible-host-required'); }
        if (!$lease || $trip['instance']!==ident($a['instance'] ?? null,32) ||
            (int)$trip['epoch']!==integer($a['epoch'] ?? null,1,9007199254740000)) { reject(409,'lease-fenced'); }
        $kind=$a['kind'] ?? '';
        if (!in_array($kind,['met','played','hosted','collected','gift','gift-out','maintained'],true)) { reject(400,'invalid-guest-event'); }
        $policy=$this->one('SELECT social,souvenirs FROM households WHERE id=?',[$trip['destination_household']]);
        if (!$policy['social'] || in_array($kind,['gift','gift-out'],true) && !$policy['souvenirs']) { reject(403,'guest-interaction-disabled'); }
        $entry=['id'=>$id,'kind'=>$kind];
        if (in_array($kind,['met','played','hosted','gift','gift-out'],true)) { $entry['peer']=ident($a['peer'] ?? null,32); }
        if (in_array($kind,['collected','gift','gift-out'],true)) {
            $entry['item']=ident($a['item'] ?? null,32);
            $type=$a['type'] ?? '';
            if (!in_array($type,['ball','toy','puzzle','ornament','component','wood','cloth','metal','wire','paper','crystal'],true)) { reject(400,'invalid-guest-event'); }
            $entry['type']=$type;
        }
        $events=$trip['checkpoint']!==null ? $this->unseal($trip['checkpoint']) : [];
        $structured=array_filter($events,'is_array');
        $items=0;
        $owned=false;
        foreach ($structured as $previous) {
            if (isset($previous['item']) && $previous['kind']!=='gift-out') { $items++; }
            if (isset($entry['item']) && $entry['item']===($previous['item'] ?? '')) {
                if ($kind!=='gift-out') { reject(409,'duplicate-visit-item'); }
                $owned=$previous['kind']!=='gift-out' && $entry['type']===$previous['type'];
            }
        }
        if ($kind==='gift-out' && !$owned) { reject(409,'guest-item-unavailable'); }
        if (count($structured)>=16 || isset($entry['item']) && $kind!=='gift-out' && $items>=4) { reject(409,'visit-journal-full'); }
        $events[]=$entry;
        $this->write('INSERT INTO visitor_receipts(trip,id) VALUES(?,?)',[$trip['id'],$id]);
        $this->write('UPDATE trips SET checkpoint=?,last_sync=?,revision=revision+1 WHERE id=?',
            [$this->sealEvents($events),$this->now,$trip['id']]);
        return ['recorded'=>true,'final'=>true];
    }

    private function leaseView(array $t): array
    {
        return $this->safeTrip($t,false)+['lease'=>(int)$t['lease'],'serial'=>(int)$t['serial']];
    }
    private function surrender(array $h,array $a): array
    {
        $t=$this->trip($a);
        $instance=ident($a['instance'] ?? null,32);
        if ($t['destination']!==$h['id']) { reject(404,'unknown-trip'); }
        if (in_array($t['state'],['waiting','done'],true)) { return ['waiting'=>true]; }
        if ($t['state']!=='visiting' || $t['instance']!==$instance ||
            (int)$t['epoch']!==integer($a['epoch'] ?? null,1,9007199254740000)) { reject(409,'lease-fenced'); }
        $event=$this->checkpoint($a['event'] ?? null,$t);
        $this->write('UPDATE trips SET revision=revision+1,last_sync=?,checkpoint=? WHERE id=?',[$this->now,$event,$t['id']]);
        $this->waiting($t['id']);
        $this->audit($h['id'],'guest-returned',$t['id']);
        return ['waiting'=>true];
    }
    private function ownerTrip(string $owner,string $actor,string $op,array $a): array
    {
        $t=$this->trip($a);
        if ($t['owner']!==$owner) { reject(404,'unknown-trip'); }
        if ($t['state']==='done') { return $this->safeTrip($t,true); }
        if ($op==='recover-at') {
            $id=ident($a['target'] ?? null,64);
            if (!$this->ownHome($id,$owner)) { reject(403,'invalid-recovery-host'); }
            $this->write('UPDATE trips SET recovery=? WHERE id=?',[$id,$t['id']]);
        } else {
            $this->write('UPDATE trips SET recall=1 WHERE id=?',[$t['id']]);
            if ($t['state']==='queued') { $this->waiting($t['id']); }
        }
        $this->audit($actor,$op,$t['id']);
        return $this->safeTrip($this->trip(['id'=>$t['id']]),true);
    }
    private function retrieval(array $h,array $a): array
    {
        $t=$this->trip($a);
        if ($t['owner']!==$h['household']) { reject(404,'unknown-trip'); }
        if ($t['state']==='waiting' && ($t['recovery'] ?? $t['home'])===$h['id'] ||
            $t['state']==='done' && $t['claimed_by']===$h['id'] && $t['ack_at']===null) { return $t; }
        reject(409,'custody-unavailable');
    }
    private function requireCompatibleRecipient(array $t,array $h): void
    {
        if ($t['checkpoint']!==null && !$this->supportsExperiences($h['id']) &&
            array_filter($this->unseal($t['checkpoint']),'is_array')) {
            reject(409,'compatible-host-required');
        }
    }
    private function returnData(array $h,array $a): array
    {
        $t=$this->retrieval($h,$a);
        $this->requireCompatibleRecipient($t,$h);
        $events=$t['checkpoint']===null ? [] : $this->unseal($t['checkpoint']);
        return $this->safeTrip($t,true)+['snapshot'=>$t['secret'],
            'events'=>array_values(array_filter($events,'is_string')),
            'experiences'=>array_values(array_filter($events,'is_array'))];
    }
    private function commitReturn(array $h,array $a): array
    {
        $t=$this->retrieval($h,$a);
        $this->requireCompatibleRecipient($t,$h);
        $epoch=integer($a['epoch'] ?? null,1,9007199254740000);
        if ($t['state']==='waiting') {
            if ((int)$t['epoch']!==$epoch) { reject(409,'stale-revision'); }
            $this->write("UPDATE trips SET state='done',epoch=epoch+1,revision=revision+1,claimed_by=? WHERE id=?",[$h['id'],$t['id']]);
            $this->audit($h['id'],'return-authority',$t['id']);
        } elseif ((int)$t['epoch']!==$epoch+1) {
            reject(409,'stale-revision');
        }
        return $this->safeTrip($this->trip(['id'=>$t['id']]),true);
    }
    private function ackReturn(array $h,array $a): array
    {
        $t=$this->trip($a);
        if ($t['state']!=='done' || $t['owner']!==$h['household'] || $t['claimed_by']!==$h['id'] ||
            (int)$t['epoch']!==integer($a['epoch'] ?? null,1,9007199254740000)) { reject(409,'custody-unavailable'); }
        if ($t['ack_at']===null) {
            $this->write('UPDATE trips SET ack_at=?,revision=revision+1,active_familiar=NULL WHERE id=?',[$this->now,$t['id']]);
            $this->audit($h['id'],'return-confirmed',$t['id']);
        }
        return ['acknowledged'=>true];
    }

    public function login(string $token): ?array
    {
        if (!preg_match('/\A[0-9a-f]{64}\z/D',$token)) { return null; }
        if (hash_equals($this->cfg['admin_bootstrap_secret'],$token)) { return ['role'=>'admin','id'=>'admin']; }
        $o=$this->owner($token);
        return $o ? ['role'=>'owner','id'=>$o['id']] : null;
    }
    public function web(string $role,string $id,array $action=[]): array
    {
        return $this->locked(function() use ($role,$id,$action) {
            $op=$action['action'] ?? '';
            if ($role==='admin') {
                $code='';
                if ($op==='registration') {
                    $code=bin2hex(random_bytes(32));
                    $this->write('INSERT INTO registration_codes(secret,expires) VALUES(?,?)',[$this->hash($code),$this->now+86400]);
                    $this->audit('admin','registration-code','');
                } elseif ($op==='maintenance') {
                    $this->purge();
                    $this->audit('admin','retention','');
                } elseif ($op!=='') { reject(400,'invalid-action'); }
                return ['code'=>$code,'health'=>$this->all('SELECT state,COUNT(*) AS total FROM trips GROUP BY state'),
                    'audit'=>$this->all('SELECT stamp,actor,action,subject FROM audit ORDER BY id DESC LIMIT 40')];
            }
            $o=$this->one('SELECT id,label,visibility,capacity,minutes,social,souvenirs FROM households WHERE id=?',[$id]);
            if (!$o) { reject(401,'owner-authentication-required'); }
            $code='';
            switch($op) {
                case 'pair-code':
                    $code=$this->makeDeviceCode($id,$action);
                    break;
                case 'friend-code': case 'friend-request': case 'friend-accept': case 'friend-decline':
                case 'friend-cancel': case 'friend-remove': case 'friend-block': case 'friend-unblock':
                    $this->manageFriend($id,$op,$action);
                    break;
                case 'settings':
                    $access=$action['visibility'] ?? '';
                    if (!in_array($access,['private','invitation','friends','public'],true)) { reject(400,'invalid-admission'); }
                    $cap=integer(filter_var($action['capacity'] ?? '',FILTER_VALIDATE_INT),0,12);
                    $minutes=integer(filter_var($action['minutes'] ?? '',FILTER_VALIDATE_INT),1,240);
                    $this->write('UPDATE households SET label=?,visibility=?,capacity=?,minutes=?,social=?,souvenirs=? WHERE id=?',
                        [label($action['label'] ?? null),$access,$cap,$minutes,(int)isset($action['social']),(int)isset($action['souvenirs']),$id]);
                    $this->audit($id,'admission-settings',$id);
                    break;
                case 'permission':
                    $other=ident($action['household'] ?? null,32);
                    $rule=$action['rule'] ?? '';
                    if ($other===$id || !$this->one('SELECT id FROM households WHERE id=?',[$other]) ||
                        !in_array($rule,['friend','invite','block','clear'],true)) { reject(400,'invalid-permission'); }
                    if ($rule==='clear') {
                        $this->write('DELETE FROM permissions WHERE destination=? AND origin=?',[$id,$other]);
                    } else {
                        $this->write('INSERT INTO permissions(destination,origin,rule) VALUES(?,?,?)
                            ON DUPLICATE KEY UPDATE rule=VALUES(rule)',[$id,$other,$rule]);
                        if ($rule==='block') {
                            $this->write("UPDATE trips SET recall=1 WHERE destination_household=? AND owner=? AND state IN ('queued','visiting')",[$id,$other]);
                        }
                    }
                    $this->audit($id,'visitor-permission',$other);
                    break;
                case 'revoke':
                    $h=ident($action['host'] ?? null,64);
                    if (!$this->ownHome($h,$id)) { reject(404,'unknown-host'); }
                    $stuck=$this->one("SELECT id FROM trips WHERE owner=? AND ack_at IS NULL AND
                        (state='done' AND claimed_by=? OR state<>'done' AND COALESCE(recovery,home)=?) LIMIT 1",[$id,$h,$h]);
                    if ($stuck) { reject(409,'assign-recovery-before-revoking-host'); }
                    $this->write('UPDATE hosts SET revoked=1, seen=0, accepting=0 WHERE id=?',[$h]);
                    $this->write("UPDATE trips SET recall=1 WHERE destination=? AND state IN ('queued','visiting')",[$h]);
                    $this->audit($id,'host-revoked',$h);
                    break;
                case 'recall': case 'recover-at':
                    $this->ownerTrip($id,$id,$op,['id'=>$action['trip'] ?? null,'target'=>$action['host'] ?? null]);
                    break;
                case 'delete':
                    $t=$this->trip(['id'=>$action['trip'] ?? null]);
                    if ($t['owner']!==$id || $t['ack_at']===null) { reject(409,'unsettled-traveller'); }
                    $this->write('UPDATE trips SET secret=NULL, checkpoint=NULL,projection=? WHERE id=?',[$this->archivedProjection(),$t['id']]);
                    $this->audit($id,'checkpoint-deleted',$t['id']);
                    break;
                case '':
                    break;
                default:
                    reject(400,'invalid-action');
            }
            if ($op!=='') { $o=$this->one('SELECT id,label,visibility,capacity,minutes,social,souvenirs FROM households WHERE id=?',[$id]); }
            $withAdmission=$this->hasOptionalTable('host_admission');
            $admission=$withAdmission ? "a.saved,CASE WHEN LEFT(a.reason,5)='v048:' THEN SUBSTRING(a.reason,6) ELSE a.reason END AS reason" : 'NULL AS saved,NULL AS reason';
            $join=$withAdmission ? 'LEFT JOIN host_admission a ON a.host=h.id' : '';
            $h=$this->all("SELECT h.id,h.label,h.seen,h.accepting,h.free_slots,h.revoked,$admission,
                (SELECT COUNT(*) FROM trips t WHERE t.destination=h.id AND t.state IN ('queued','visiting')) AS assigned
                FROM hosts h $join WHERE h.household=? ORDER BY h.label",[$id]);
            $owned=$this->all('SELECT * FROM trips WHERE owner=? ORDER BY state=\'done\',last_sync DESC LIMIT 80',[$id]);
            $guests=$this->all("SELECT * FROM trips WHERE destination_household=? AND state IN ('queued','visiting') ORDER BY last_sync DESC LIMIT 48",[$id]);
            return ['owner'=>$o,'code'=>$code,'hosts'=>$h,'owned'=>array_map(fn($t)=>$this->safeTrip($t,true),$owned),
                'guests'=>array_map(fn($t)=>$this->safeTrip($t,false),$guests),'directory'=>$this->directory($id),
                'permissions'=>$this->all('SELECT origin,rule FROM permissions WHERE destination=? ORDER BY origin',[$id]),'now'=>$this->now]+$this->friendsView($id);
        });
    }
}
