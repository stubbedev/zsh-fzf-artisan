<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Symfony\Component\Console\Input\InputOption;

abstract class BaseCommand extends Command
{
    protected function getOptions()
    {
        return [
            ['mode', null, InputOption::VALUE_REQUIRED, 'How to run'],
            ['dry-run', null, InputOption::VALUE_NONE, 'Change nothing'],
        ];
    }
}
