<?php

return [
    'enabled' => env('TOOLS_ENABLED', false),
    'experimental' => env('TOOLS_EXPERIMENTAL', false),
    'legacy' => [
        'commands' => env('TOOLS_LEGACY', true),
    ],
];
