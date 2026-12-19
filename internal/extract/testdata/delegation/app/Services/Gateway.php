<?php

namespace App\Services;

class Gateway
{
    private const DRIVERS = ['stripe' => 1, 'paddle' => 2];

    public function connect(string $driver): void
    {
        $x = self::DRIVERS[$driver] ?? null;
    }
}
