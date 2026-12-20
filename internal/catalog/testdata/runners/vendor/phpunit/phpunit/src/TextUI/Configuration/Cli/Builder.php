<?php declare(strict_types=1);
namespace PHPUnit\TextUI\CliArguments;

final class Builder
{
    private const array LONG_OPTIONS = [
        'bootstrap=',
        'colors==',
        'columns=',
        'configuration=',
        'filter=',
        'help',
        'no-coverage',
        'stop-on-defect',
        'testsuite=',
    ];

    private const string SHORT_OPTIONS = 'd:c:h';
}
