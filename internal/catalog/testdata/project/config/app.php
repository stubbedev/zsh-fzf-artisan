<?php
return [
    'name' => env('APP_NAME', 'Laravel'),
    'env' => env('APP_ENV'),
    'debug' => (bool) env('APP_DEBUG', false),
    'timeout' => -1,
    'locale' => 'en',
    'cipher' => "AES-256-CBC",
    'enabled' => true,
    'providers' => ['A', 'B', 'C'],
    'path' => base_path('x'),
];
