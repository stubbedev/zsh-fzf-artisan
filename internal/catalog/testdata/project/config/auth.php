<?php
return [
    'guards' => ['web' => ['driver' => 'session'], 'api' => ['driver' => 'token']],
    'passwords' => ['users' => ['provider' => 'users']],
];
