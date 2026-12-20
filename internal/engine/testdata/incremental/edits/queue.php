<?php

return [
    'default' => env('QUEUE_CONNECTION', 'redis'),
    'connections' => [
        'database' => ['driver' => 'database', 'queue' => 'jobs'],
        'redis' => ['driver' => 'redis', 'queue' => 'emails'],
    ],
];
