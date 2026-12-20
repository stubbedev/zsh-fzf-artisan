<?php

namespace Acme\Tools;

use Acme\Tools\Commands\AlwaysCommand;
use Acme\Tools\Commands\EnabledCommand;
use Acme\Tools\Commands\ExperimentalCommand;
use Acme\Tools\Commands\LegacyCommand;
use Illuminate\Support\ServiceProvider;

class ToolsServiceProvider extends ServiceProvider
{
    public function register(): void
    {
        $this->mergeConfigFrom(__DIR__.'/../config/tools.php', 'tools');
    }

    public function boot(): void
    {
        if ($this->app->runningInConsole()) {
            $this->commands([AlwaysCommand::class]);
        }

        if (config('tools.enabled')) {
            $this->commands([EnabledCommand::class]);
        }

        if ($this->app['config']->get('tools.experimental')) {
            $this->commands([ExperimentalCommand::class]);
        } elseif (! config()->get('tools.legacy.commands')) {
            return;
        } else {
            $this->commands([LegacyCommand::class]);
        }
    }
}
