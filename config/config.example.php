<?php
// Copy OUTSIDE the web root and Git checkout, restrict permissions, then replace placeholders.
// Not loaded by the scaffold. Future runtime must reject missing/default credentials.
return [
    'base_url' => 'https://df-travel-hub.famosindustries.ch',
    'db_host' => 'REPLACE_ME',
    'db_name' => 'REPLACE_ME',
    'db_user' => 'REPLACE_ME',
    'db_password' => 'REPLACE_ME',
    'encryption_key' => 'REPLACE_ME',
    'admin_bootstrap_secret' => 'REPLACE_ME',
];
