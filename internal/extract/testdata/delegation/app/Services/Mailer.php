<?php

namespace App\Services;

class Mailer
{
    public function send(string $channel): void
    {
        switch ($channel) {
            case 'mail':
            case 'sms':
                break;
        }
    }
}
