<?php

namespace App\Console\Commands;

use App\Support\Modes;

class ChildCommand extends BaseCommand
{
    protected $name = 'app:child';

    protected $description = 'Run the child';

    public function handle(): int
    {
        return $this->option('mode') === Modes::FAST ? 0 : 1;
    }
}
