<?php
class SyncCommand extends Command
{
    protected $signature = 'app:sync {source} {--mode=} {--path=}';

    public function handle(): int
    {
        if (!in_array($this->argument('source'), ['github', 'gitlab'])) {
            return 1;
        }
        if (!in_array($this->option('mode'), ['fast', 'slow'])) {
            return 1;
        }
        return 0;
    }
}
