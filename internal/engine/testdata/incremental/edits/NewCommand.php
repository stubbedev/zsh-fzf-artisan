<?php

namespace App\Console\Commands;

class NewCommand extends BaseCommand
{
    protected $signature = 'app:new {--level=}';

    public function handle(): int
    {
        return $this->option('level') === 'high' ? 0 : 1;
    }
}
