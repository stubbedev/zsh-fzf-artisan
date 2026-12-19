<?php
class SyncCommand extends Command
{
    protected $signature = 'app:sync {source} {--mode=}';

    private const MODE_HIDDEN = 'hidden';
    private const EXTRA_MODES = ['debug', 'trace'];

    public function handle(): int
    {
        $src = $this->argument('source');
        if ($src === 'github' || $src == 'gitlab') {
            return 1;
        }
        if ($this->argument('source') !== 'bitbucket') {
            return 1;
        }
        if (in_array($this->argument('source'), ['svn', 'hg'], true)) {
            return 1;
        }
        if (!in_array($this->argument('source'), ['zip', 'rar'])) {
            return 1;
        }
        $n = match ($src) {
            'a', 'b' => 1,
            'c' => 2,
            default => 0,
        };
        switch ($this->option('mode')) {
            case 'fast':
                break;
            case 'slow':
                break;
        }
        $mode = $this->option('mode') ?? 'ignored-default';
        if ($mode === 'medium') {
            return 1;
        }
        if ('turbo' === $mode) {
            return 1;
        }
        if ($mode === self::MODE_HIDDEN) {
            return 1;
        }
        if ($mode === '"' || $mode === ' ') {
            return 1;
        }
        if (in_array($mode, self::EXTRA_MODES)) {
            return 1;
        }
        return 0;
    }
}
