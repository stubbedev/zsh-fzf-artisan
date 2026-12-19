<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Symfony\Component\Console\Input\InputArgument;

abstract class BaseLegacy extends Command
{
    protected function getArguments()
    {
        return [['name', InputArgument::REQUIRED, 'The name']];
    }
}
