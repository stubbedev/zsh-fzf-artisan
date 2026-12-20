<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Symfony\Component\Console\Input\InputArgument;
use Symfony\Component\Console\Input\InputDefinition;
use Symfony\Component\Console\Input\InputOption;

class ReportCommand extends Command
{
    protected $name = 'report:build';

    protected $description = 'Build a report';

    private string $format;

    public function __construct()
    {
        $this->format = 'pdf';

        parent::__construct();
    }

    protected function configure()
    {
        $help = 'Output format, defaults to ';
        $kind = 'report';

        $this->setDefinition(new InputDefinition([
            new InputArgument('period', InputArgument::REQUIRED, 'The period to report on'),
        ]));

        tap($this, function ($command) use ($help) {
            $command->addOption('format', 'f', InputOption::VALUE_REQUIRED, $help.$this->format, $this->format);
        });

        $this->addOption('namespace', null, InputOption::VALUE_REQUIRED, 'Defaults to '.app()->getNamespace().'Reports');

        tap($this, fn ($command) => $command->addOption('draft', null, InputOption::VALUE_NONE, 'Mark the '.$kind.' as a draft'));
    }
}
