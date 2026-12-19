<?php

return Application::configure(basePath: dirname(__DIR__))
    ->withCommands([\App\Jobs\RegisteredCommand::class])
    ->create();
