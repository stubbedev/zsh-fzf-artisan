<?php

namespace Acme\Pkg;

use Illuminate\Support\ServiceProvider;

class AcmeServiceProvider extends ServiceProvider
{
    public function boot(): void
    {
        $this->commands([Cli\Sweep::class]);
    }
}
