<?php

namespace App\Console\Commands\Deep;

use App\Console\Commands\BaseCommand;

class DeepCommand extends BaseCommand
{
    protected $signature = 'app:deep {--depth=}';

    public function handle(): int
    {
        return $this->option('depth') === 'bottom' ? 0 : 1;
    }
}
