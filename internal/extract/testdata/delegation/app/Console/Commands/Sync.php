<?php

namespace App\Console\Commands;

use App\Actions\SyncAction;
use App\Services\Gateway;
use App\Services\Mailer;
use Illuminate\Console\Command;

class Sync extends Command
{
    protected $signature = 'app:sync {source} {--mode=} {--channel=} {--driver=} {--format=}';

    public function __construct(private Gateway $gateway)
    {
        parent::__construct();
    }

    public function handle(Mailer $mailer): int
    {
        app(SyncAction::class)->handle($this->argument('source'));
        (new SyncAction())->mode($this->option('mode'));
        $this->gateway->connect($this->option('driver'));
        $mailer->send($this->option('channel'));
        SyncAction::format($this->option('format'));

        return 0;
    }
}
