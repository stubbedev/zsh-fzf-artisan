<?php

namespace App\Console\Commands\Soya;

use App\Console\Commands\Soya\Dam\Data;
use App\Enums\Pattern;
use App\Enums\{
    Pattern as Colour,
};
use Illuminate\Console\Command;

class Soya extends Command
{
    protected $signature = 'client:soya {site} {--pattern=} {--colour=} {--code=} {--name=}';

    public function handle(): int
    {
        $site = $this->argument('site');
        if (!in_array($site, [Data::SITE_A, Data::SITE_B, Data::SITE_C])) {
            return 1;
        }
        $validNames = collect(Pattern::cases())->pluck('name')->toArray();
        if (!in_array($this->option('pattern'), $validNames)) {
            return 1;
        }
        if (!in_array($this->option('colour'), Colour::cases())) {
            return 1;
        }
        if (!in_array($this->option('code'), Pattern::values(), true)) {
            return 1;
        }
        if (!in_array($this->option('name'), array_map(fn (Pattern $p) => $p->name, Pattern::cases()))) {
            return 1;
        }

        return 0;
    }
}
