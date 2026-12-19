<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputOption;

class Legacy extends BaseLegacy
{
    protected $name = 'legacy:run';

    protected $description = 'Run the legacy thing';

    protected $hidden = true;

    protected function getOptions()
    {
        return [
            ['queue', 'Q', InputOption::VALUE_OPTIONAL | InputOption::VALUE_IS_ARRAY, 'Queues', null],
            ['force', null, InputOption::VALUE_NONE, 'Force it'],
            new InputOption('limit', 'l', InputOption::VALUE_REQUIRED, 'Limit', 10),
        ];
    }
}
