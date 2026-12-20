<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;

class RunTestsCommand extends Command
{
    protected $signature = 'test {--filter=}';

    public function handle(): int
    {
        return 0;
    }
}
