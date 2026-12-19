<?php

namespace App\Enums;

enum Source: string
{
    case Github = 'github';
    case Gitlab = 'gitlab';
    case Svn = 'svn';
}
