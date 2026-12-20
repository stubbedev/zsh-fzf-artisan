<?php

namespace App\Providers;

class AppServiceProvider extends ServiceProvider
{
    public function boot(): void
    {
        $this->publishes(['x' => 'y'], ['app-assets', 'migrations']);
    }
}
