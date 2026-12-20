<?php

namespace Acme\Tools\Commands;

use Illuminate\Console\Command;

class AlwaysCommand extends Command
{
    protected $signature = 'tools:always';

    protected $description = 'The always tool';
}
