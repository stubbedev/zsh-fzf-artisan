<?php

namespace App\Modules\Billing\Console\Commands;

use Illuminate\Console\Command;

class ChargeCommand extends Command
{
    protected $signature = 'billing:charge {customer}';
}
