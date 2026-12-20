<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;

class SyncCommand extends Command
{
    protected $signature = 'app:sync {source} {--store=}';

    public function handle(): int
    {
        return in_array($this->argument('source'), ['github', 'gitlab']) ? 0 : 1;
    }
}
