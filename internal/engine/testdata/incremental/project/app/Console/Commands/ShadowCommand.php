<?php

namespace App\Console\Commands;

class ShadowCommand extends ShadowBase
{
    protected $name = 'app:shadow';

    protected $description = 'Run in the shadow';

    public function handle(): int
    {
        return 0;
    }
}
