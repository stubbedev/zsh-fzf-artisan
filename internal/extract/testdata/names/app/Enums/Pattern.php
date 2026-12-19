<?php

namespace App\Enums;

enum Pattern: string
{
    case Alpha = 'a';
    case Beta = 'b';
    case Gamma = 'c';

    public static function values(): array
    {
        return array_column(self::cases(), 'value');
    }
}
