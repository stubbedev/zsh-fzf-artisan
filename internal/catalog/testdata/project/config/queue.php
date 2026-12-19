<?php
return [
    'connections' => [
        'redis' => ['driver' => 'redis', 'queue' => env('REDIS_QUEUE', 'default')],
        'database' => ['driver' => 'database', 'queue' => 'jobs'],
    ],
];
