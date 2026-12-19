<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;

class Embed extends Command
{
    protected $signature = 'app:embed {target} {--type=} {--from=} {--to=} {--level=}';

    private const HANDLERS = ['images' => 'a', 'videos' => 'b'];

    protected array $drivers = ['s3' => true, 'local' => true];

    public function handle(): int
    {
        $typeOption = $this->option('type');
        $typeFilter = ($typeOption === null || $typeOption === '')
            ? null
            : strtolower(trim((string) $typeOption));
        if ($typeFilter !== null && !in_array($typeFilter, ['images', 'documents'], true)) {
            return 1;
        }

        $value = $this->option('from');
        if ($value === 'github') {
            return 1;
        }
        $value = $this->option('to');
        if ($value === 'gitlab') {
            return 1;
        }

        $this->dispatchTo($this->argument('target'));

        if ($this->option('level') == 1 || $this->option('level') === 2) {
            return 1;
        }

        return 0;
    }

    private function dispatchTo(string $target): void
    {
        if (isset(self::HANDLERS[$target])) {
            return;
        }
        if (array_key_exists($target, $this->drivers)) {
            return;
        }
        match ($target) {
            'queue' => null,
            default => null,
        };
    }
}
