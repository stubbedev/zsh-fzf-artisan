<?php

use Illuminate\Support\Facades\Artisan;

Artisan::command('mail:send {user} {--queue=}', function (string $user) {
})->purpose('Send a marketing email');

Artisan::command('billing:charge {other}', function () {
});
