<?php

namespace Acme\Pkg;

class AcmeServiceProvider extends ServiceProvider
{
    public function boot(): void
    {
        $this->publishes([__DIR__.'/../config/acme.php' => config_path('acme.php')], 'acme-config');
        $this->publishesMigrations([__DIR__.'/../database' => database_path('migrations')], ['acme-migrations', 'migrations']);
    }
}
