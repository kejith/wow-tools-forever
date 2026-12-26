"""Runs checks side by side and prints one line for each, with the whole output only of those that fail."""
import concurrent.futures
import subprocess
import time


def run(command, cwd):
    """Returns whether the command succeeded, its output and the seconds it took."""
    start = time.monotonic()
    try:
        result = subprocess.run(
            [str(part) for part in command], cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL,
            text=True, encoding="utf-8", errors="replace",
        )
        ok, output = result.returncode == 0, result.stdout
    except OSError as error:
        ok, output = False, str(error)
    return ok, output.strip(), time.monotonic() - start


def run_all(jobs, workers=5):
    """`jobs`: (name, command, folder, test of the output or None). Returns the names of those that failed."""
    failed = {}
    wide = max((len(name) for name, *_ in jobs), default=0)
    with concurrent.futures.ThreadPoolExecutor(workers) as pool:
        waiting = {pool.submit(run, command, cwd): (name, accept) for name, command, cwd, accept in jobs}
        for future in concurrent.futures.as_completed(waiting):
            name, accept = waiting[future]
            ok, output, seconds = future.result()
            ok = ok and (accept is None or accept(output))
            print(f"  {'ok    ' if ok else 'FAILED'} {name:<{wide}} {seconds:6.1f} s", flush=True)
            if not ok:
                failed[name] = output
    for name, output in failed.items():
        print(f"\n---- {name}\n{output}", flush=True)
    return sorted(failed)
