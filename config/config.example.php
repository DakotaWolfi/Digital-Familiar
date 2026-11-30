<?php
// Copy outside both the checkout and document root. Restrict to the PHP account.
return [
    'base_url' => 'https://df-travel-hub.famosindustries.ch',
    'db_host' => 'REPLACE_ME',
    'db_port' => 3306,
    'db_name' => 'REPLACE_ME',
    'db_user' => 'REPLACE_ME',
    'db_password' => 'REPLACE_ME',
    'encryption_key' => 'REPLACE_ME', // 32 separately generated random bytes, hex
    'admin_bootstrap_secret' => 'REPLACE_ME', // a different 32 random bytes, hex
    'recovery_hold' => false, // activate before any database restore
    'retention_days' => 14, // acknowledged returns only
];
