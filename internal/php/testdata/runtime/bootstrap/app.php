<?php

require __DIR__.'/../app/commands.php';

return new class
{
    public function make(): object
    {
        return new class
        {
            public function bootstrap(): void
            {
            }

            public function all(): array
            {
                return commands();
            }
        };
    }
};
