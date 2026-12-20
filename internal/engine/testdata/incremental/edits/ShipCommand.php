<?php

namespace App\Modules\Shipping\Console\Commands;

use Illuminate\Console\Command;

class ShipCommand extends Command
{
    protected $signature = 'shipping:ship {order}';
}
