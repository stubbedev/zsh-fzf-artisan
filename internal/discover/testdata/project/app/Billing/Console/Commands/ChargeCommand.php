<?php

namespace App\Billing\Console\Commands;

use Illuminate\Console\Command;

class ChargeCommand extends Command
{
    protected $signature = 'billing:charge {tier : The tier} {--dry-run}';

    protected $description = 'Charge customers';

    public function handle(): int
    {
        return in_array($this->argument('tier'), ['free', 'paid']) ? 0 : 1;
    }
}
