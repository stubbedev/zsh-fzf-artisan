<?php

namespace Acme\Tools\Commands;

use Illuminate\Console\Command;

class LegacyCommand extends Command
{
    protected $signature = 'tools:legacy';

    protected $description = 'The legacy tool';
}
