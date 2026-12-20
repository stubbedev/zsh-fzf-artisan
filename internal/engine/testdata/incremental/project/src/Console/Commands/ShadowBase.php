<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Symfony\Component\Console\Input\InputOption;

abstract class ShadowBase extends Command
{
    protected function getOptions()
    {
        return [
            ['depth', null, InputOption::VALUE_REQUIRED, 'How deep to go'],
        ];
    }
}
