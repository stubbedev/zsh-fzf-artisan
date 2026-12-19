<?php

namespace App\Console\Commands;

use App\Enums\Source;

class SyncCommand extends Command
{
    protected $signature = 'app:sync {source} {--kind=} {--label=}';

    public function handle(): int
    {
        if ($this->argument('source') === Source::Github->value) {
            return 1;
        }
        Source::tryFrom($this->option('kind'));
        if (in_array($this->argument('source'), array_column(Source::cases(), 'value'))) {
            return 1;
        }
        if ($this->option('label') === Source::Svn->name) {
            return 1;
        }
        return 0;
    }
}
