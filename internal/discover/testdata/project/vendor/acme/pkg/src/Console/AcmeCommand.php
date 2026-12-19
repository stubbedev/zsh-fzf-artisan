<?php

namespace Acme\Pkg\Console;

use Symfony\Component\Console\Attribute\AsCommand;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputOption;

#[AsCommand(name: 'acme:go|acme:run', description: 'Go, acme')]
class AcmeCommand extends Command
{
    protected function configure(): void
    {
        $this
            ->addArgument('target', InputArgument::IS_ARRAY, 'Targets')
            ->addOption('color', ['c'], InputOption::VALUE_NEGATABLE, 'Colour output');
    }
}
