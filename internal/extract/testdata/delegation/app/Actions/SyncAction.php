<?php

namespace App\Actions;

class SyncAction extends BaseAction
{
    public function handle(string $source): void
    {
        if ($source === 'github' || $source === 'gitlab') {
            return;
        }
        $this->inner($source);
    }

    public function mode(?string $mode): void
    {
        match ($mode) {
            'fast', 'slow' => null,
            default => null,
        };
    }

    public static function format(string $format): void
    {
        in_array($format, ['json', 'csv'], true);
    }
}
