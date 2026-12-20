<?php

namespace Acme\Tools\Commands;

use Illuminate\Console\Command;

class EnabledCommand extends Command
{
    protected $signature = 'tools:enabled';

    protected $description = 'The enabled tool';
}
