#! /bin/bash

trap '' INT

while true; do
	read -p "press enter to start " ans
	[[ $ans == "done" ]] && break

	(
		trap - INT
		cd runner && dotnet GameRunner.dll &
		cd engine && sleep 1 && dotnet Engine.dll &
		cd logger && sleep 1 && dotnet Logger.dll &

		wait
	)
done
