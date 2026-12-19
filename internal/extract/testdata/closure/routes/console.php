<?php

use Illuminate\Support\Facades\Artisan;

Artisan::command('mail:send {user} {--queue=}', function (string $user, $queue) {
    if ($user === 'admin' || $queue === 'mails') {
        return;
    }
    $this->info($this->option('queue') === 'high' ? 'x' : 'y');
})->purpose('Send mail');

Artisan::command('app:test {user}', function (string $user) {
    if ($user === 'root') {
        return;
    }
});
