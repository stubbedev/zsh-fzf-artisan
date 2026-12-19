<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Illuminate\Contracts\Console\PromptsForMissingInput;
use Illuminate\Validation\Rule;
use Illuminate\Validation\Rules\In;
use function Laravel\Prompts\select;

class Ship extends Command implements PromptsForMissingInput
{
    protected $signature = 'app:ship {target} {stack} {--env=} {--region=} {--mode=} {--tier=} {--size=} {--zone=} {--speed=}';

    protected function promptForMissingArgumentsUsing(): array
    {
        return [
            'target' => fn () => select('Where?', ['staging', 'production']),
            'stack' => function () {
                return $this->choice('Stack?', ['lamp' => 'LAMP', 'lemp' => 'LEMP']);
            },
        ];
    }

    public function handle(): int
    {
        $env = $this->option('env') ?? $this->choice('Which env?', ['staging', 'production']);
        $region = $this->option('region') ?: select(
            label: 'Region?',
            options: ['eu' => 'Europe', 'us' => 'United States'],
        );
        $zone = $this->option('zone');
        if (! $zone) {
            $zone = $this->components->choice('Zone?', ['a', 'b']);
        }

        $validator = Validator::make($this->arguments() + $this->options(), [
            'mode' => ['nullable', 'in:fast,safe'],
            'tier' => ['nullable', Rule::in(['free', 'paid'])],
            'size' => 'required|in:s,m,l',
            'speed' => [new In(['slow', 'quick'])],
        ]);

        return $validator->fails() ? 1 : 0;
    }
}
